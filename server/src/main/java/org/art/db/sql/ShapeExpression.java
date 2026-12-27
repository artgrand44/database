package org.art.db.sql;

import net.sf.jsqlparser.expression.Expression;
import net.sf.jsqlparser.expression.ExpressionVisitor;
import net.sf.jsqlparser.parser.ASTNodeAccessImpl;

public class ShapeExpression extends ASTNodeAccessImpl implements Expression {
	private static final long serialVersionUID = 1L;
	
	private Expression latitude;
	private Expression longitude;
	private Expression size;
	private boolean box;
	
	public ShapeExpression(Expression latitude, Expression longitude, Expression size, boolean box) {
		this.latitude = latitude;
		this.longitude = longitude;
		this.size = size;
		this.box = box;
	}
 
	@Override
	public void accept(ExpressionVisitor expressionVisitor) {
		// TODO Auto-generated method stub
		
	}
	
	public String toString() {
		return String.format("%s(%s, %s, %s)", this.box ? "inbox" : "incircle", this.latitude.toString(), this.longitude.toString(), this.size.toString()); 
	}

	public Expression getLatitude() {
		return latitude;
	}

	public void setLatitude(Expression latitude) {
		this.latitude = latitude;
	}

	public Expression getLongitude() {
		return longitude;
	}

	public void setLongitude(Expression longitude) {
		this.longitude = longitude;
	}

	public Expression getSize() {
		return size;
	}

	public void setSize(Expression size) {
		this.size = size;
	}

	public boolean isBox() {
		return box;
	}

	public void isBox(boolean rectangle) {
		this.box = rectangle;
	}
	
}
